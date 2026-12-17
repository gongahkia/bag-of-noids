package main

import (
	"errors"

	"github.com/gongahkia/hot-cross-buns/internal/config"
)

// errLocalInference is the message of the retired Local Only mode. Local
// models were removed on 17 December 2026 and Local Only went with them, so
// nothing returns this any more; voice settings still name it.
var errLocalInference = errors.New("Local Only was removed with local models on 17 December 2026.")

// errRetiredLocalModel is returned when a request names the retired local
// provider, for example a saved default from before local models were removed.
var errRetiredLocalModel = errors.New(config.RetiredLocalModelNotice)
