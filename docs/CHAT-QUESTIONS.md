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
  it how and when; nothing looks for questions in ordinary text.
- **A tap** sends the answer as an ordinary message. With a draft in the box, the
  answer is added to the draft instead of sending it. It never approves anything:
  approvals keep their own card.
- **Typing** always works too. Only the newest unanswered question can be tapped;
  older ones stay with the chosen answer marked.
- **Anything else** in the block (one answer, seven, no question) shows as text.
- **Copied, spoken and quoted** replies read as plain words (`plainAsk` in
  `web/public/ask.mjs`). `web/public/choices.mjs` draws the card.
