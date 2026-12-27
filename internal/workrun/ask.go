package workrun

// askGuidance offers a question with answers to tap. The block is part of the
// reply's own text, so it works the same in a quick reply, a task and a background
// task. The model alone decides when to use it. The short prompts for models with
// little room leave it out: their space goes to the request and its tools. The page
// draws it (web/public/ask.mjs, choices.mjs); a tap sends the answer as an ordinary
// message and never approves anything.
const askGuidance = "When the person has to choose before you can go on, or would rather tap than type, you may end a reply with one question to tap, as a fenced block inside the reply text:\n" +
	"```ask\nWhich day suits you?\n- Saturday\n- Sunday\n```\n" +
	"The question comes first, then two to six short, different answers in the person's own words; yes or no works too. Start every answer with \"- [ ] \" when several can be picked. " +
	"They can always type something else, so never add an answer such as Other, and don't repeat the question outside the block. Use it only when the answer changes what you do next. " +
	"Never use it to ask permission for an action: a tapped answer approves nothing."
