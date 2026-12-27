package workrun

import "github.com/gongahkia/bag-of-noids/internal/agent"

// askGuidance offers a question with answers to tap. The block is part of the
// reply's own text, so it works the same in a quick reply, a task and a background
// task. The model alone decides when to use it. The short prompts for models with
// little room get shortAskGuidance, when it fits (offerAsk). The page
// draws it (web/public/ask.mjs, choices.mjs); a tap sends the answer as an ordinary
// message and never approves anything.
const askGuidance = "When the person has to choose before you can go on, or would rather tap than type, you may end a reply with one question to tap, as a fenced block inside the reply text:\n" +
	"```ask\nWhich day suits you?\n- Saturday\n- Sunday\n```\n" +
	"The question comes first, then two to six short, different answers in the person's own words; yes or no works too. Start every answer with \"- [ ] \" when several can be picked. " +
	"They can always type something else, so never add an answer such as Other, and don't repeat the question outside the block. Use it only when the answer changes what you do next. " +
	"Never use it to ask permission for an action: a tapped answer approves nothing."

const shortAskGuidance = "Whenever you ask the person something and can guess likely answers, ask it only in this block at the end of the reply, never in a sentence too. They tap one answer:\n```ask\nQuestion?\n- One answer\n- Another\n```\nGive two to six short answers. Only for choosing several, like toppings, write each as `- [ ] Answer`. Never use it to ask permission."

// offerAsk adds the short wording to a short prompt that has room to spare. The
// request, its tools and the chat so far come first: a quarter of the model's input
// stays free, so nothing is dropped or shortened for it.
func offerAsk(profile agent.ContextPolicy, turn agent.TurnRequest, overhead int) agent.TurnRequest {
	with := turn
	with.System += "\n" + shortAskGuidance
	if limit := profile.InputLimit(); profile.RequestTokens(with)+max(256, overhead) <= limit-limit/4 {
		return with
	}
	return turn
}
