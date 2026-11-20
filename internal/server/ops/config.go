package ops

import "fmt"

// MaxDrainSeconds bounds Config.DrainSeconds. The wait runs in a before-stop
// hook, whose window is the shutdown timeout app.Execute sets (5 s); a longer
// wait would be cut off there instead of taking effect.
const MaxDrainSeconds = 4

// Config is the optional operations listener, serving the liveness and
// readiness probes apart from the business servers.
type Config struct {
	// Address is where the probes listen, such as "127.0.0.1:8900". Empty
	// disables the listener, which is the default.
	Address string `json:"address" yaml:"address"`
	// DrainSeconds is how long shutdown waits after /readyz starts answering
	// 503 and before the servers stop, so a load balancer that polls the probe
	// can take the instance out of rotation first. 0 does not wait.
	DrainSeconds int `json:"drain_seconds" yaml:"drain_seconds"`
}

// Validate reports a DrainSeconds outside 0..MaxDrainSeconds.
func (c Config) Validate() error {
	if c.DrainSeconds < 0 || c.DrainSeconds > MaxDrainSeconds {
		return fmt.Errorf("drain_seconds must be between 0 and %d", MaxDrainSeconds)
	}
	return nil
}
