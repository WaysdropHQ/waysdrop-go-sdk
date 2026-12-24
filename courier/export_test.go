package courier

// What the tests reach that users of the package do not.

// NoRandom takes the random part out of the waits, so that tests are quick.
func NoRandom(c *CourierClient) { c.random = func() float64 { return 0 } }

// RetryWait is retryWait.
var RetryWait = retryWait
