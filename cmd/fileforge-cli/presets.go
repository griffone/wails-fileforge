package main

import (
	"flag"
	"fmt"
	"io"
	"strings"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/presets"
)

// runPresets dispatches `presets list`, `presets export` and `presets import`.
// None of them runs a job: the catalog is a configuration store.
func runPresets(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		printPresetsUsage(stderr)
		return exitValidation
	}

	switch args[0] {
	case "help", "-h", "--help":
		printPresetsUsage(stdout)
		return exitSuccess
	case "list":
		return runPresetsList(args[1:], stdout, stderr)
	case "export":
		return runPresetsExport(args[1:], stdout, stderr)
	case "import":
		return runPresetsImport(args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "unknown presets command %q\n\n", args[0])
		printPresetsUsage(stderr)
		return exitValidation
	}
}

// runPresetsList prints the stored presets, optionally filtered to one tool.
func runPresetsList(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("presets list", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	asJSON := flags.Bool("json", false, "print one machine-readable JSON object on stdout")
	toolID := flags.String("tool", "", "only list this tool's presets")
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			fmt.Fprintln(stdout, "usage: fileforge-cli presets list [--tool <toolID>] [--json]")
			return exitSuccess
		}
		fmt.Fprintln(stderr, err)
		return exitValidation
	}
	if flags.NArg() > 0 {
		fmt.Fprintf(stderr, "unexpected argument %q\n", flags.Arg(0))
		return exitValidation
	}

	s := newStack()
	defer s.close()

	response := s.presets.ListPresets(*toolID)
	if *asJSON {
		writeJSON(stdout, response)
		return exitSuccess
	}

	if len(response.Presets) == 0 {
		fmt.Fprintln(stderr, "no presets stored")
		return exitSuccess
	}
	for _, preset := range response.Presets {
		fmt.Fprintf(stdout, "%s\t%s\t%s\n", preset.ToolID, preset.Name, preset.ID)
	}

	return exitSuccess
}

// normalizePathArgs reorders flags before the single positional path so both
// `presets import file --overwrite` and `presets import --overwrite file`
// parse. valueFlags names the flags that consume the next token.
func normalizePathArgs(args []string, valueFlags map[string]struct{}) []string {
	flags := make([]string, 0, len(args))
	positionals := make([]string, 0, 1)
	for index := 0; index < len(args); index++ {
		arg := args[index]
		if !strings.HasPrefix(arg, "-") {
			positionals = append(positionals, arg)
			continue
		}

		flags = append(flags, arg)
		name := arg
		if eq := strings.IndexByte(arg, '='); eq >= 0 {
			name = arg[:eq]
		}
		if _, takesValue := valueFlags[name]; takesValue && !strings.Contains(arg, "=") && index+1 < len(args) {
			index++
			flags = append(flags, args[index])
		}
	}

	return append(flags, positionals...)
}

// runPresetsExport writes one .ffpreset.json file and reports where it went.
func runPresetsExport(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("presets export", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	toolID := flags.String("tool", "", "only export this tool's presets")
	if err := flags.Parse(normalizePathArgs(args, map[string]struct{}{"-tool": {}, "--tool": {}})); err != nil {
		if err == flag.ErrHelp {
			fmt.Fprintln(stdout, "usage: fileforge-cli presets export <path> [--tool <toolID>]")
			return exitSuccess
		}
		fmt.Fprintln(stderr, err)
		return exitValidation
	}
	if flags.NArg() != 1 {
		fmt.Fprintln(stderr, "usage: fileforge-cli presets export <path> [--tool <toolID>]")
		return exitValidation
	}

	s := newStack()
	defer s.close()

	response := s.presets.ExportPresets(flags.Arg(0), *toolID)
	if !response.Success {
		fmt.Fprintln(stderr, response.Message)
		return exitValidation
	}

	fmt.Fprintf(stdout, "exported %d presets to %s\n", response.Exported, response.Path)
	return exitSuccess
}

// runPresetsImport validates and applies one .ffpreset.json file. A file whose
// entries could not be applied at all exits 2 so a script does not treat a
// rejected import as success.
func runPresetsImport(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("presets import", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	overwrite := flags.Bool("overwrite", false, "replace a stored preset with the same tool and name")
	if err := flags.Parse(normalizePathArgs(args, nil)); err != nil {
		if err == flag.ErrHelp {
			fmt.Fprintln(stdout, "usage: fileforge-cli presets import <path> [--overwrite]")
			return exitSuccess
		}
		fmt.Fprintln(stderr, err)
		return exitValidation
	}
	if flags.NArg() != 1 {
		fmt.Fprintln(stderr, "usage: fileforge-cli presets import <path> [--overwrite]")
		return exitValidation
	}

	s := newStack()
	defer s.close()

	response := s.presets.ImportPresets(flags.Arg(0), *overwrite)
	if !response.Success {
		fmt.Fprintln(stderr, response.Message)
		return exitValidation
	}

	fmt.Fprintf(stdout, "imported %d, skipped %d, %d invalid\n", response.Imported, response.Skipped, len(response.Invalid))
	for _, conflict := range response.Conflicts {
		action := "kept"
		if conflict.Overwritten {
			action = "overwrote"
		}
		fmt.Fprintf(stdout, "%s\t%s\t%s\n", action, conflict.ToolID, conflict.Name)
	}
	for _, issue := range response.Invalid {
		fmt.Fprintf(stdout, "invalid\t%s\t%s\t%s\n", issue.ToolID, issue.Name, issue.Reason)
	}

	if response.Imported == 0 && len(response.Invalid) > 0 {
		return exitValidation
	}

	return exitSuccess
}

// presetRunOptions resolves `run tool --preset <name>` into job options.
// Explicit --option values win over the preset.
func presetRunOptions(service presetResolver, toolID, name string, explicit map[string]any) (map[string]any, *models.JobError) {
	options, jobErr := service.ResolveByName(strings.TrimSpace(toolID), strings.TrimSpace(name))
	if jobErr != nil {
		return nil, jobErr
	}

	return presets.MergeOptions(options, explicit), nil
}

// presetResolver is the slice of the preset service the run command needs.
type presetResolver interface {
	ResolveByName(toolID, name string) (map[string]any, *models.JobError)
}

func printPresetsUsage(w io.Writer) {
	fmt.Fprint(w, `fileforge-cli presets manages named tool-option presets.

Usage:
  fileforge-cli presets list [--tool <toolID>] [--json]
  fileforge-cli presets export <path> [--tool <toolID>]
  fileforge-cli presets import <path> [--overwrite]

A preset stores the option values of one tool. Passwords and destination
options are never stored, and tools that handle a password cannot be preset.
Exporting writes one .ffpreset.json file; importing validates every entry and
reports duplicates, skipped and invalid entries without touching the stored
catalog when the file itself is unreadable.

Run a tool from a preset with:
  fileforge-cli run tool <toolID> --preset <name> --input PATH [--option key=value...]

An explicit --option always wins over the preset value.
`)
}
