package modelcatalog

import (
	"context"
	"strings"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/gongahkia/hot-cross-buns/internal/config"
	"github.com/gongahkia/hot-cross-buns/internal/rattles"
)

// Config contains only the state and callbacks required by model management.
// It intentionally excludes composer, execution, review, and worktree state.
type Config struct {
	Provider          string
	Model             string
	BaseURL           string
	StateDir          string
	Theme             string
	CustomProviders   []config.CustomProvider
	ModelAliases      map[string]string
	ProviderEndpoints map[string]string
	ProviderOptions   map[string]map[string]string
	ModelManagement   ManagementBackend
	// RenameModel saves a display name for provider/model; an empty name
	// restores the original. It returns the saved aliases.
	RenameModel        func(ctx context.Context, provider, model, name string) (map[string]string, error)
	SaveModelSelection func(provider, model string) error
	SaveCloudModel     func(CloudModelSetup) error
}

type screen uint8

const (
	catalogScreen screen = iota
	closedScreen
)

type noticeKind uint8

const (
	noticeInfo noticeKind = iota
	noticeError
	noticeSuccess
)

type notice struct {
	text string
	kind noticeKind
}

// Model is the private Bubble Tea state behind Panel.
type Model struct {
	config      Config
	screen      screen
	provider    textinput.Model
	model       textinput.Model
	localModels localModelsState
	notice      notice
	width       int
	height      int
}

func newModel(config Config) Model {
	config.Theme = normalizeCatalogTheme(config.Theme)
	if strings.TrimSpace(config.Provider) == "" {
		config.Provider = "openai"
	}
	provider := textinput.New()
	provider.SetValue(config.Provider)
	model := textinput.New()
	model.SetValue(config.Model)
	localSpinner := spinner.New(spinner.WithSpinner(spinner.Spinner{
		Frames: rattles.BrailleDots.Frames,
		FPS:    rattles.BrailleDots.Interval,
	}))
	return Model{
		config:      config,
		screen:      catalogScreen,
		provider:    provider,
		model:       model,
		localModels: newLocalModelsState(localSpinner),
	}
}

func (m Model) Init() tea.Cmd { return nil }
func (m Model) View() string  { return "" }

func (m Model) Update(message tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := message.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case spinner.TickMsg:
		if m.localModels.action != localModelIdle {
			var command tea.Cmd
			m.localModels.spinner, command = m.localModels.spinner.Update(msg)
			return m, command
		}
	case cloudModelSetupSavedMsg:
		return m.updateCloudModelSetupSaved(msg)
	case credentialStatusesMsg:
		return m.updateCredentialStatuses(msg)
	case credentialRemovedMsg:
		return m.updateCredentialRemoved(msg)
	case customProviderSavedMsg:
		return m.updateCustomProviderSaved(msg)
	case customProviderRemovedMsg:
		return m.updateCustomProviderRemoved(msg)
	case customProviderDiscoverMsg:
		return m.updateCustomProviderDiscovered(msg)
	case customProviderAppliedMsg:
		return m.updateCustomProviderApplied(msg)
	case localModelDoneMsg:
		return m.updateLocalModelDone(msg)
	}
	return m, nil
}

// Selection persistence is owned by the explicit callbacks above. A focused
// catalog has no composer draft or run preflight to update.
func (m *Model) persistDraft()       {}
func (m *Model) refreshPreflight()   {}
func (m *Model) focusField() tea.Cmd { return nil }
