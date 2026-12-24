package workapp

import (
	"context"
	"fmt"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gongahkia/bag-of-noids/internal/uisnapshot"
)

type recallStatusDone struct {
	Status RecallStatus
	Err    error
}

func (m *Model) recallStatusCommand() tea.Cmd {
	if m.config.RecallStatus == nil {
		return nil
	}
	if m.recallChecking > 0 {
		return nil
	}
	m.recallChecking++
	read := m.config.RecallStatus
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		status, err := read(ctx)
		return recallStatusDone{status, err}
	}
}

func (m *Model) openRecall() tea.Cmd {
	m.section, m.home, m.launcher, m.sectionNotice = "memory", false, false, "Checking recall readiness…"
	return m.recallStatusCommand()
}

func (m Model) updateRecallKey(key tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.recallChecking > 0 || m.config.RecallStatus != nil && m.recall.State == "" {
		switch key.String() {
		case "a", "h", "u", "l", "o", "g", "d", "v", "enter":
			m.sectionNotice = "Memory settings are not ready. Wait for loading to finish, or press R to retry."
			return m, nil
		}
	}
	if m.recallConfirm != "" {
		switch key.String() {
		case "esc":
			m.recallConfirm = ""
		case "enter":
			choice := m.recallConfirm
			m.recallConfirm = ""
			if choice == "history-upload" {
				if m.config.ConfigureHistoryEmbeddings == nil {
					m.sectionNotice = "History embedding settings are unavailable."
					return m, nil
				}
				if err := m.config.ConfigureHistoryEmbeddings(m.recall.Provider, true); err != nil {
					m.sectionNotice = err.Error()
					return m, nil
				}
				m.sectionNotice = "Cloud chat-history embeddings enabled for future requests."
				return m, m.recallStatusCommand()
			}
			if m.config.ConfigureRecall == nil {
				m.sectionNotice = "Memory configuration unavailable."
				return m, nil
			}
			if err := m.config.ConfigureRecall(choice, choice != "basic"); err != nil {
				m.sectionNotice = err.Error()
				return m, nil
			}
			m.sectionNotice = "Saved recall selection. Chat processing remains controlled by /model."
			command := m.recallStatusCommand()
			return m, command
		}
		return m, nil
	}
	switch key.String() {
	case "esc":
		m.section = ""
	case "r":
		command := m.recallStatusCommand()
		return m, command
	case "d", "v":
		if m.config.ConfigureMemorySynthesis == nil {
			m.sectionNotice = "Memory synthesis settings are unavailable."
			return m, nil
		}
		mode := "auto"
		if key.String() == "d" && m.recall.MemorySynthesisMode != "off" {
			mode = "off"
		}
		if key.String() == "v" && m.recall.MemorySynthesisMode != "review" {
			mode = "review"
		}
		if err := m.config.ConfigureMemorySynthesis(mode); err != nil {
			m.sectionNotice = err.Error()
			return m, nil
		}
		m.recall.MemorySynthesisMode = mode
		m.sectionNotice = "Memory synthesis updated. Existing saved notes and originals are kept."
		return m, m.recallStatusCommand()
	case "a":
		if m.config.ConfigureChatLearning == nil {
			m.sectionNotice = "Chat learning settings are unavailable."
			return m, nil
		}
		enabled := !m.recall.LearnFromChats
		if err := m.config.ConfigureChatLearning(enabled); err != nil {
			m.sectionNotice = err.Error()
			return m, nil
		}
		m.recall.LearnFromChats = enabled
		m.sectionNotice = "Chat learning updated. Existing saved memories remain available; explicit remember and forget requests still work."
		command := m.recallStatusCommand()
		return m, command
	case "h":
		if m.config.ConfigureChatHistory == nil {
			m.sectionNotice = "Chat history settings are unavailable."
			return m, nil
		}
		enabled := !m.recall.ReferToChats
		if err := m.config.ConfigureChatHistory(enabled); err != nil {
			m.sectionNotice = err.Error()
			return m, nil
		}
		m.recall.ReferToChats = enabled
		m.sectionNotice = "Earlier-chat retrieval updated for new requests. Current chats and saved memories are kept. Requests already running retain their supplied context."
		command := m.recallStatusCommand()
		return m, command
	case "u":
		if m.config.ConfigureHistoryEmbeddings == nil {
			m.sectionNotice = "History embedding settings are unavailable."
			return m, nil
		}
		if m.recall.Provider == "" || m.recall.Provider == "basic" || m.recall.Provider == "ollama" {
			m.sectionNotice = "Basic word matching uploads nothing. Choose a cloud retrieval provider to configure its separate upload."
			return m, nil
		}
		if !m.recall.HistoryEmbeddings {
			m.recallConfirm = "history-upload"
			return m, nil
		}
		if err := m.config.ConfigureHistoryEmbeddings(m.recall.Provider, false); err != nil {
			m.sectionNotice = err.Error()
			return m, nil
		}
		m.sectionNotice = "Cloud history embedding upload disabled. Lexical chat recall remains available."
		return m, m.recallStatusCommand()
	case "l":
		m.recallConfirm = "basic"
	case "o":
		m.recallConfirm = "openai"
	case "g":
		m.recallConfirm = "gemini"
	case "c":
		return m.openModels()
	case "k":
		return m.openContext("", true)
	}
	return m, nil
}

func (m Model) recallPanel() uisnapshot.Panel {
	p := uisnapshot.Panel{Kind: "memory", Title: "Memory & privacy settings", Notice: m.sectionNotice, Subtitle: "Choose how Bag of Noids finds saved knowledge. You control what is stored and supplied."}
	if m.recallConfirm != "" {
		p.Kind, p.Title = "confirmation", "Review memory setup"
		lines := []string{}
		if m.recallConfirm == "history-upload" {
			lines = []string{"Allow chat-history embeddings with " + m.recall.Provider + ".", "This separately uploads eligible conversation excerpts, retained task output, and search queries to the selected embedding provider in bounded batches.", "Saved history remains local. Turning this off stops future history embedding calls; selected excerpts still go to your chosen chat model.", "Existing embedding caches can be cleared in Data & backups."}
		} else if m.recallConfirm == "basic" {
			lines = []string{"Use basic word matching to find saved knowledge. Nothing is downloaded or uploaded.", "Saved knowledge remains in local Bag of Noids storage. Selected context still goes to your configured chat model."}
		} else {
			lines = []string{fmt.Sprintf("Use %s for enhanced retrieval.", m.recallConfirm), "This uploads eligible saved memory and note text, plus search queries, to that embedding provider.", "A separate API key is required. Local Bag of Noids storage remains on this computer.", "Chat processing uses the model chosen in /model and may use a different provider."}
		}
		p.Blocks = []uisnapshot.Block{{Title: "Data and processing", Lines: lines}}
		label := map[string]string{"history-upload": "allow chat-history upload", "basic": "use basic word matching", "openai": "use OpenAI retrieval", "gemini": "use Gemini retrieval"}[m.recallConfirm]
		p.Hints = []uisnapshot.Hint{{Shortcut: "Enter", Action: label}, {Shortcut: "Esc", Action: "cancel"}}
		return p
	}
	p.Subtitle = "What Bag of Noids remembers about you, and how it uses it. Everything is stored on this computer."
	p.Blocks = []uisnapshot.Block{
		{Title: "Finding things", Lines: []string{valueOrNone(m.recall.State), m.recall.Detail}},
		{Title: "Where your memories live", Collapsible: true, Lines: []string{valueOrDefault(m.recall.Storage, "Memories, notes, transcripts, and Work records are stored in your private Bag of Noids state directory on this computer.")}},
		{Title: "How memories are found", Collapsible: true, Lines: []string{valueOrDefault(m.recall.Retrieval, "Basic word matching works without a model download. Enhanced recall is an optional cloud opt-in.")}},
		{Title: "What the chat model sees", Collapsible: true, Lines: []string{valueOrDefault(m.recall.Chat, "Selected saved context and task sources are supplied to the model chosen in /model. A cloud chat model processes that context remotely even when storage and retrieval are local.")}},
		{Title: "Summarising memories", Collapsible: true, Lines: []string{valueOrDefault(m.recall.MemorySynthesisDetail, "Starts at 40 eligible saved items or 32 KiB of saved text, with at most one bounded pass per day."), "Now and then, your chat model reads related memories and writes short summaries. Automatic saves summaries that pass a source check and sends conflicts to Suggestions. Review first sends every summary to Suggestions. Off stops it. Your original memories stay as they are.", "A cloud chat model reads these memories remotely and uses your normal provider billing. This step cannot use tools, files or take actions."}},
		{Title: "Tidying up", Collapsible: true, Lines: []string{valueOrDefault(m.recall.MemoryUpkeepDetail, "Once a day, exact duplicate memories and memories expired for over 30 days move to a restorable archive. Nothing is deleted, and topics stay remembered.")}},
		{Title: "Learning from chats", Collapsible: true, Lines: []string{"Every chat in this profile shares the same memories.", "With Learn from chats on, lasting facts and preferences you state are saved with the chat they came from. One-off task details are not saved. With it off, nothing is saved automatically, but \"remember…\" and \"forget…\" still work.", "Refer to earlier chats lets a new request search your other conversations. Memories on other devices only arrive through Device sync below."}},
		{Title: "Correcting or forgetting", Collapsible: true, Lines: []string{"Open Saved knowledge to correct or forget something, or leave it out of the next reply.", "Forgetting stops a source chat from being searched later. It does not delete old messages or files. To delete data, use Data & backups.", "Feedback ratings are kept for you to review. They do not retrain your model."}},
	}
	fallback := "Readiness not available"
	learning := "Off"
	if m.recall.LearnFromChats {
		learning = "On"
	}
	history := "Off"
	if m.recall.ReferToChats {
		history = "On"
	}
	if m.recallChecking > 0 && m.recall.State == "" {
		learning, history = "Checking…", "Checking…"
	}
	matching := m.recall.Provider
	if matching == "" || matching == "ollama" {
		matching = "basic"
	}
	p.Summary = []uisnapshot.Field{{Label: "Matching", Value: matching}, {Label: "Chat model", Value: valueOrDefault(m.options.ModelName, m.modelStatus.Model)}, {Label: "Summarising memories", Value: map[string]string{"": "Checking…", "auto": "Automatic", "off": "Off", "review": "Review first"}[m.recall.MemorySynthesisMode]}, {Label: "Chat history sent for cloud search", Value: map[bool]string{true: "On", false: "Off"}[m.recall.HistoryEmbeddings]}, {Label: "Finding things", Value: valueOrDefault(m.recall.State, fallback)}, {Label: "Learn from chats", Value: learning}, {Label: "Refer to earlier chats", Value: history}}
	p.Blocks[0].Lines = []string{m.recall.Detail}
	if len(m.recall.PersonalSummary) != 0 {
		// What it knows comes first: it is what people open this screen to check.
		p.Blocks = append([]uisnapshot.Block{{Title: "What Bag of Noids knows about you", Lines: append([]string{}, m.recall.PersonalSummary...)}}, p.Blocks...)
	}
	if m.recallChecking > 0 {
		p.Hints = []uisnapshot.Hint{{Shortcut: "R", Action: "refresh"}, {Shortcut: "Esc", Action: "back"}}
	} else {
		p.Hints = []uisnapshot.Hint{{Shortcut: "D", Action: map[bool]string{true: "turn summaries on", false: "turn summaries off"}[m.recall.MemorySynthesisMode == "off"]}, {Shortcut: "V", Action: map[bool]string{true: "save summaries automatically", false: "review summaries first"}[m.recall.MemorySynthesisMode == "review"]}, {Shortcut: "U", Action: map[bool]string{true: "stop cloud history upload", false: "review cloud history upload"}[m.recall.HistoryEmbeddings], Group: "more"}, {Shortcut: "A", Action: map[bool]string{true: "turn chat learning off", false: "turn chat learning on"}[m.recall.LearnFromChats]}, {Shortcut: "H", Action: map[bool]string{true: "turn earlier-chat retrieval off", false: "turn earlier-chat retrieval on"}[m.recall.ReferToChats]}, {Shortcut: "L", Action: "use basic matching"}, {Shortcut: "O", Action: "use OpenAI", Group: "more"}, {Shortcut: "G", Action: "use Gemini", Group: "more"}, {Shortcut: "K", Action: "saved knowledge"}, {Shortcut: "C", Action: "chat model", Group: "more"}, {Shortcut: "R", Action: "refresh"}, {Shortcut: "Esc", Action: "back"}}
	}
	return p
}
func valueOrDefault(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}
