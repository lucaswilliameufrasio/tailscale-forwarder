package proxies

import (
	"errors"
	"fmt"
)

const (
	minPort = 1
	maxPort = 65535
)

var (
	// ErrNotFound marks a resource that does not exist.
	ErrNotFound = errors.New("not found")

	// ErrSourcePortInUse marks a duplicate source_port conflict.
	ErrSourcePortInUse = errors.New("source port already in use")

	// ErrNameInUse marks a duplicate service name.
	ErrNameInUse = errors.New("name already in use")

	// parsing errors (envprovider)
	errInvalidConnectionMapping = errors.New("invalid connection mapping")
	errInvalidSourcePort        = errors.New("invalid source port")
	errInvalidTargetPort        = errors.New("invalid target port")
	errDuplicateSourcePort      = errors.New("duplicate source port")
	errPortOutOfRange           = fmt.Errorf("port out of range (must be %d-%d)", minPort, maxPort)
)
