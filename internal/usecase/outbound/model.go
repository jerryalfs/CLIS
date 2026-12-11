package outbound

import "time"

// recordTimeout bounds the bookkeeping write after a vendor call. It runs on a context detached
// from the job deadline (see settle in util.go), so it needs its own bound.
const recordTimeout = 2 * time.Second
