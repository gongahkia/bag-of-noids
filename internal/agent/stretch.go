package agent

const lastStepNotice = "\n\nBag of Noids: this is the last step of this run and no tools are left. Answer the person now with what you have done and found so far. Say plainly what is not finished, and that they can ask you to carry on. Do not claim anything that did not happen."

// stretchProgress tells a long job from one going round in circles: whether at
// least half of a stretch's tool calls worked and had not been made before.
type stretchProgress struct {
	calls, useful int
	seen          map[string]bool
}

func (p *stretchProgress) record(call ToolCall, err error) {
	p.calls++
	key := call.Name + " " + CanonicalToolArguments(call.Arguments)
	if err == nil && !p.seen[key] {
		p.useful++
	}
	p.seen[key] = true
}

// keeps also lets a run on that was resumed at the very end of a stretch, since
// its calls were made before it stopped. Otherwise no calls is no progress.
func (p *stretchProgress) keeps(resumedHere bool) bool {
	return p.useful*2 >= p.calls && (p.calls > 0 || resumedHere)
}
