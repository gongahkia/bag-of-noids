package workrun

// askGuidance offers a question with answers to tap in every chat reply. The block
// is part of the reply's own text, so it works the same in a quick reply, a task
// and a background task. The model alone decides when to use it. The page draws it
// (web/public/ask.mjs, choices.mjs); a tap sends the answer as an ordinary message
// and never approves anything.
const askGuidance = "When you need the person to choose before you can go on, or they would rather tap than type, you may end a reply with one question they can tap, as a fenced block inside the reply text:\n" +
	"```ask\nWhich day suits you?\n- Saturday\n- Sunday\n```\n" +
	"Put the question on the first line, then two to six short, different answers, each worded as the person would say it. Start every answer with \"- [ ] \" instead of \"- \" when several can be picked. " +
	"A yes or no question works the same way. They can always type instead, so never add an answer such as Other. Don't repeat the question or its answers outside the block. Use it at most once in a reply, and only when the answer changes what you do next. " +
	"Never use it to ask permission for an action: approvals have their own controls, and a tapped answer approves nothing."
