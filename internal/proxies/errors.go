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
	// validation errors
	errNameRequired              = errors.New("name is required")
	errTargetAddrInvalid         = errors.New("invalid target address")
	errSourcePortInUse           = errors.New("source port already in use")

	// parsing errors (envprovider)
	errInvalidConnectionMapping = errors.New("invalid connection mapping")
	errInvalidSourcePort        = errors.New("invalid source port")
	errInvalidTargetPort        = errors.New("invalid target port")
	errDuplicateSourcePort      = errors.New("duplicate source port")
	errPortOutOfRange           = fmt.Errorf("port out of range (must be %d-%d)", minPort, maxPort)
)
