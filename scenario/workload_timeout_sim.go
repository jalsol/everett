//go:build sim

package scenario

import (
	"time"

	"github.com/neria-cloud/gosim/rt"
)

func setWorkloadTimeout() error {
	return rt.SetTimeout(time.Second)
}
