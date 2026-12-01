import { Extension } from '@tiptap/core';

import { normalizeParagraphStyle } from './document-model';

const STYLE_CLASS = /(?:^|\s)doc-p-(normal|lead|caption)(?:\s|$)/;

/**
 * Adds the `style` attribute (`normal|lead|caption`) to every paragraph and
 * renders it as `doc-p-<style>`, the same value the backend reads under
 * `paragraph.attrs.style`. Headings keep their level, so they never take it.
 */
export const ParagraphStyle = Extension.create({
  name: 'paragraphStyle',

  addGlobalAttributes() {
    return [
      {
        types: ['paragraph'],
        attributes: {
          style: {
            default: 'normal',
            parseHTML: (element) => {
              const match = STYLE_CLASS.exec(
                element.getAttribute('class') ?? '',
              );
              return match ? match[1] : 'normal';
            },
            renderHTML: (attributes) => ({
              class: `doc-p-${normalizeParagraphStyle(attributes['style'])}`,
            }),
          },
        },
      },
    ];
  },
});
