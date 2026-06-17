package proxies

import (
	"errors"
	"fmt"
	"net"
	"slices"
	"strings"
)

func ValidateService(s Service, existingPorts []int) error {
	var errs []error

	if strings.TrimSpace(s.Name) == "" {
		errs = append(errs, errNameRequired)
	}

	if s.SourcePort < minPort || s.SourcePort > maxPort {
		errs = append(errs, fmt.Errorf("%w: %d", errInvalidSourcePort, s.SourcePort))
	}

	if s.TargetPort < minPort || s.TargetPort > maxPort {
		errs = append(errs, fmt.Errorf("%w: %d", errInvalidTargetPort, s.TargetPort))
	}

	if strings.TrimSpace(s.TargetAddr) == "" {
		errs = append(errs, errTargetAddrInvalid)
	} else if net.ParseIP(s.TargetAddr) == nil && !isValidHostname(s.TargetAddr) {
		errs = append(errs, fmt.Errorf("%w: %s", errTargetAddrInvalid, s.TargetAddr))
	}

	if slices.Contains(existingPorts, s.SourcePort) {
		errs = append(errs, fmt.Errorf("%w: %d", errSourcePortInUse, s.SourcePort))
	}

	return errors.Join(errs...)
}

func isValidHostname(host string) bool {
	if len(host) > 253 {
		return false
	}
	for _, part := range strings.Split(host, ".") {
		if len(part) == 0 || len(part) > 63 {
			return false
		}
	}
	return strings.Count(host, ".") >= 0
}
