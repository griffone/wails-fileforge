import { Node } from '@tiptap/core';
import { TextSelection } from '@tiptap/pm/state';

declare module '@tiptap/core' {
  interface Commands<ReturnType> {
    pageBreak: {
      /** Inserts a page break at the current block boundary. */
      insertPageBreak: () => ReturnType;
    };
  }
}

/**
 * A block-level marker that survives round trips as `{type:'pageBreak'}`.
 *
 * The backend subset allows `pageBreak` only between blocks, so the command
 * inserts it after the top-level block holding the cursor instead of at the
 * selection: the marker can never end up inside a paragraph.
 */
export const PageBreak = Node.create({
  name: 'pageBreak',
  group: 'block',
  atom: true,
  selectable: true,

  parseHTML() {
    return [{ tag: 'div[data-page-break]' }];
  },

  renderHTML() {
    return ['div', { class: 'doc-page-break', 'data-page-break': '' }];
  },

  addCommands() {
    return {
      insertPageBreak:
        () =>
        ({ state, tr }) => {
          const breakType = state.schema.nodes['pageBreak'];
          if (!breakType) {
            return false;
          }

          const { $from } = state.selection;
          const position = $from.depth >= 1 ? $from.after(1) : $from.pos;
          const pageBreak = breakType.create();
          tr.insert(position, pageBreak);

          const paragraphType = state.schema.nodes['paragraph'];
          const paragraph = paragraphType?.createAndFill();
          const cursor = paragraph
            ? position + pageBreak.nodeSize + 1
            : position + pageBreak.nodeSize;

          if (paragraph) {
            tr.insert(position + pageBreak.nodeSize, paragraph);
          }

          if (cursor <= tr.doc.content.size) {
            tr.setSelection(TextSelection.near(tr.doc.resolve(cursor)));
          }

          return true;
        },
    };
  },

  addKeyboardShortcuts() {
    return {
      'Mod-Enter': () => this.editor.commands.insertPageBreak(),
    };
  },
});
