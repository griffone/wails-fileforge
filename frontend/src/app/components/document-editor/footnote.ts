import { Mark, mergeAttributes } from '@tiptap/core';

/**
 * A footnote reference: a superscript span that carries the note text in its
 * `data-footnote` attribute. The backend stores it as the `footnote` mark with
 * a `{text}` attribute and renders it as a real footnote on export.
 *
 * The mark is not inclusive, so typing after a reference never extends it.
 */
export const Footnote = Mark.create({
  name: 'footnote',
  inclusive: false,

  addAttributes() {
    return {
      text: {
        default: '',
        parseHTML: (element) => element.getAttribute('data-footnote') ?? '',
        renderHTML: (attributes) => ({
          'data-footnote': typeof attributes['text'] === 'string'
            ? attributes['text']
            : '',
        }),
      },
    };
  },

  parseHTML() {
    return [{ tag: 'sup[data-footnote]' }];
  },

  renderHTML({ HTMLAttributes }) {
    return [
      'sup',
      mergeAttributes(HTMLAttributes, { class: 'doc-footnote' }),
      0,
    ];
  },
});
