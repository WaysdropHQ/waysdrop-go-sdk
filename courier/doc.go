// Package courier runs a courier company's Waysdrop jobs from your own
// server: get job requests, accept them, choose the rider, finish each stop.
//
//	client, err := courier.NewCourierClient(courier.Options{APIKey: os.Getenv("WAYSDROP_COURIER_KEY")})
//	if err != nil {
//		return err
//	}
//	account, err := client.GetCourierAccount(ctx)
//
// The company's owner makes the key on the courier website, under API. The key
// decides everything: wsc_test_... works with practice jobs, wsc_live_... with
// real ones. Keep it on your server.
//
// Every method has the name of the API's operation, and takes, in this order:
// the context, the ids in the path, the body or the filters, then options. It
// gives you the answer's data. A call that did not work is a *CourierError:
// get it with errors.As and switch on its Code.
//
// Webhooks need no client: see ConstructCourierEvent.
//
// This package has its own client and key, and shares nothing with the
// merchant client of the module's root package.
package courier
