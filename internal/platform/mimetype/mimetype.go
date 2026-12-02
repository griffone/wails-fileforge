// Package mimetype sniffs a content type from bytes. It is a tiny leaf package
// so packages that only need sniffing never import net/http themselves: the
// privacy import guard can then reserve net/http for the netguard choke point
// and the loopback media server.
package mimetype

import "net/http"

// Detect reports the MIME type of content from its leading bytes.
func Detect(content []byte) string {
	return http.DetectContentType(content)
}
