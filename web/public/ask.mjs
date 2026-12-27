// A question the noid ends a reply with, as a fenced block in the reply's text:
//   ```ask
//   Which day suits you?
//   - Saturday
//   - Sunday
//   ```
// "- [ ] " before every answer means several can be picked. The model decides
// when to use one (askGuidance in internal/workrun/ask.go). No DOM in here: the
// server reads these too. choices.mjs draws them.
const block = /^[ \t]*```ask[ \t]*\n([\s\S]*?)(?:\n[ \t]*```[ \t]*$|$(?![\s\S]))/gm;
export const MIN_ANSWERS = 2, MAX_ANSWERS = 6;

// undefined for anything that isn't a question with two to six different answers,
// which is then shown as ordinary text.
export function parseAsk(source) {
  const question = [], options = []; let boxes = 0;
  for (const line of String(source ?? '').split('\n').map(line => line.trim()).filter(Boolean)) {
    const answer = /^[-*]\s+(\[[ xX]?\]\s*)?(.+)$/.exec(line);
    if (!answer) { if (options.length) return; question.push(line); continue; }
    if (answer[1]) boxes++;
    options.push(answer[2].trim());
  }
  if (!question.length || options.length < MIN_ANSWERS || options.length > MAX_ANSWERS || new Set(options).size !== options.length || options.some(text => text.length > 160)) return;
  return { question: question.join(' '), options, many: boxes === options.length };
}
// The reply as someone would read it without buttons: copied, spoken or quoted.
export function plainAsk(text) {
  return String(text ?? '').replace(block, (_, inside) => inside.replace(/^([ \t]*[-*]\s+)\[[ xX]?\]\s*/gm, '$1').trim());
}
export const hasAsk = text => [...String(text ?? '').matchAll(block)].some(match => parseAsk(match[1]));
// What a tap sends, and which answers a message picked.
export const answerText = picked => picked.join(', ');
export function pickedAnswers(ask, reply) {
  const text = String(reply ?? '').trim(), one = ask.options.filter(option => option === text);
  if (one.length || !ask.many) return one;
  const some = ask.options.filter(option => text.includes(option));
  // typed words come after the picked ones.
  return some.length && (text === answerText(some) || text.startsWith(answerText(some) + ', ')) ? some : [];
}
