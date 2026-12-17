package modelcatalog

import (
	"context"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
)

type localModelAction uint8

const (
	localModelIdle localModelAction = iota
	localModelRenaming
	localModelDiscovering
)

type localModelConfirmation uint8

const (
	localModelNoConfirmation localModelConfirmation = iota
	localModelConfirmRemoveCredential
	localModelConfirmRemoveCustom
	localModelConfirmSaveCustom
	localModelConfirmApplyDiscovery
)

type localModelOperation struct {
	cancel context.CancelFunc
	done   chan localModelOperationDone
}

type localModelOperationDone struct {
	aliases map[string]string
	err     error
}

type localModelDoneMsg struct {
	operation *localModelOperation
	done      localModelOperationDone
}

// localModelsState is the catalog panel's working state. The name predates
// the removal of local models on 17 December 2026; it now holds only the
// cloud and custom-provider catalog.
type localModelsState struct {
	action        localModelAction
	confirmation  localModelConfirmation
	operation     *localModelOperation
	spinner       spinner.Model
	generation    uint64
	cloudIndex    int
	renaming      *modelRename
	cloudSetup    *cloudModelSetupForm
	customSetup   *customProviderSetupForm
	pendingCustom *CustomProviderSetup
	discovery     *CustomProviderDiscovery
	credentials   map[string]StoredCredentialStatus
}

type cloudModelEntry struct {
	provider   string
	model      string
	name       string
	status     string
	selectable bool
	custom     bool
}

type modelRename struct {
	provider string
	model    string
	input    textinput.Model
}

func newLocalModelsState(spinner spinner.Model) localModelsState {
	return localModelsState{spinner: spinner}
}
