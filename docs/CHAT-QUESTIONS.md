# Questions with answers to tap

A noid can end a chat reply with a question and two to six answers to tap. It is
part of the reply's text, so quick replies, tasks and background tasks all work the
same way and it survives a restart:

    ```ask
    Which day suits you?
    - Saturday
    - Sunday
    ```

`- [ ] ` before every answer lets the person pick several, then Send.

- **Who decides:** the model, always. `askGuidance` (`internal/workrun/ask.go`) tells
  it how and when; nothing looks for questions in ordinary text. The short prompts for
  models with little room get a shorter wording, and only when a quarter of the model's
  input stays free (`offerAsk`), so the very smallest don't ask this way.
- **A tap** sends the answer as an ordinary message. With a draft in the box, the
  answer is added to the draft instead of sending it. It never approves anything:
  approvals keep their own card.
- **Something else**, the last pill, turns into a field to type in. Enter or the arrow
  sends it, Escape closes it; when several can be picked, it joins them on Send. What is
  picked or typed survives the chat being drawn again. The message box always works too.
- **Its noids:** each answer gets one drawn for it, in one request to the chat's light
  model for the whole question (`cmd/bag-of-noids/answer_noids.go`). Six plain noids show
  until it arrives, usually 12 to 24 seconds later, and stay if it fails. Only the newest open
  question is drawn. Drawings are kept under a hash of the question, never its words, in
  `answer-noids.json` (`web/answer-noids.mjs`). Settings › Conversation › Draw noids for
  answers turns it off; it is on by default and costs roughly 6,500 to 8,000 tokens a question.
- Only the newest unanswered question can be tapped;
  older ones stay with the chosen answer marked.
- **Anything else** in the block (one answer, seven, no question) shows as text.
- **Copied, spoken and quoted** replies read as plain words (`plainAsk` in
  `web/public/ask.mjs`). `web/public/choices.mjs` draws the card.
