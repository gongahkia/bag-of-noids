// The Sources chip under an answer, one per run, opening the retained
// evidence for that answer. Chips are reused across redraws of one chat and
// dropped when the chat changes; at most 128 are kept.
import { answerContextView, sourceChip } from './answer-context.mjs';

export function sourceChips({ call, current, browser, openSources, detailShows }) {
  let chatContext = '';
  const kept = new Map();
  function reset(context) {
    if (chatContext === context) return;
    for (const chip of kept.values()) chip.dispose();
    kept.clear(); chatContext = context;
  }
  function element(run, context) {
    if (!kept.has(run)) {
      const chip = sourceChip({ request: () => call({ op: 'answer-context', context, run, previews: false }),
        current: () => current() === context,
        open: () => {
          const view = answerContextView({ request: () => call({ op: 'answer-context', context, run }),
            openFile: reference => browser.openFile({ key: JSON.stringify([context, run, 'evidence', reference.id]), name: reference.label,
              load: async () => {
                if (!reference.preview) throw new Error(reference.error || 'A retained preview is unavailable for this source.');
                return { kind: 'text', text: reference.preview.text, truncated: reference.preview.truncated, note: 'Retained source excerpt' };
              },
            }),
            current: () => current() === context && detailShows(view.element) });
          openSources(view.element, run); void view.load();
        },
      });
      chip.element.dataset.contextRun = run; kept.set(run, chip);
      if (kept.size > 128) { const oldest = kept.keys().next().value; kept.get(oldest).dispose(); kept.delete(oldest); }
    }
    return kept.get(run).element;
  }
  return { reset, element };
}
