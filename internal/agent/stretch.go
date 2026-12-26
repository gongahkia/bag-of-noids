package agent

const lastStepNotice = "\n\nBag of Noids: this is the last step of this run and no tools are left. Answer the person now with what you have done and found so far. Say plainly what is not finished, and that they can ask you to carry on. Do not claim anything that did not happen."

// stretchProgress tells a long job from one going round in circles: whether at
// least half of a stretch's tool calls worked and were new. The same call is new
// again once something else has been tried, such as reading a page after a click.
type stretchProgress struct {
	calls, useful, tried int
	seen                 map[string]int // how many different calls had worked when it was last made
}

func (p *stretchProgress) record(call ToolCall, err error) {
	p.calls++
	key := call.Name + " " + CanonicalToolArguments(call.Arguments)
	last, repeated := p.seen[key]
	if err == nil && !repeated {
		p.tried++
	}
	if err == nil && (!repeated || p.tried > last) {
		p.useful++
	}
	p.seen[key] = p.tried
}

// keeps also lets a run on that was resumed at the very end of a stretch, since
// its calls were made before it stopped. Otherwise no calls is no progress.
func (p *stretchProgress) keeps(resumedHere bool) bool {
	return p.useful*2 >= p.calls && (p.calls > 0 || resumedHere)
}

// maxSameRefusals ends a run when the same finishing check fails this many
// times, so the person gets the answer there is instead of waiting for it.
const maxSameRefusals = 4
