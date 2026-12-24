// Command practice-job runs one practice job, from request to delivered. It
// rings nobody and moves no money. You need a test key: the company's owner
// makes one on the courier website, under API.
//
//	export WAYSDROP_COURIER_KEY="wsc_test_..."
//	go run ./examples/courier/practice-job              # one drop-off
//	go run ./examples/courier/practice-job three_drops  # three of them
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/WaysdropHQ/waysdrop-go-sdk/v2/courier"
)

func main() {
	log.SetFlags(0)
	scenario := courier.PracticeScenarioSimple
	if len(os.Args) > 1 {
		scenario = courier.PracticeScenario(os.Args[1])
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	err := run(ctx, scenario)
	var failed *courier.CourierError
	switch {
	case errors.As(err, &failed):
		log.Fatalf("%s: %s (%s)\n%s\nFor support: %s",
			failed.Operation, failed.Message, failed.Code, failed.NextStep, failed.CorrelationID)
	case err != nil:
		log.Fatal(err)
	}
}

func run(ctx context.Context, scenario courier.PracticeScenario) error {
	client, err := courier.NewCourierClient(courier.Options{
		APIKey:  os.Getenv("WAYSDROP_COURIER_KEY"),
		BaseURL: os.Getenv("WAYSDROP_COURIER_BASE_URL"), // leave it out: only for a test server of your own
	})
	if err != nil {
		return err
	}
	account, err := client.GetCourierAccount(ctx)
	if err != nil {
		return err
	}
	if account.Livemode {
		return errors.New("this is a live key: use a test key here")
	}
	fmt.Println("Hello,", account.Company.Name)

	// 1. A customer books a delivery. In real life you hear it from job.requested.
	created, err := client.CreatePracticeJob(ctx, courier.CreatePracticeJobRequest{Scenario: scenario})
	if err != nil {
		return err
	}

	// 2. Find the request, and a rider who can take it.
	request, err := findRequest(ctx, client, created.JobID)
	if err != nil {
		return err
	}
	if len(request.Offers) == 0 {
		return errors.New("no rider can take the request")
	}
	offer := request.Offers[0]
	fmt.Printf("A request, for %s %s (in the smallest unit)\n", request.Pay.AmountMinor, request.Pay.Currency)

	// 3. Accept it for that rider.
	accepted, err := client.AcceptJob(ctx, request.ID, courier.AcceptJobRequest{RiderID: offer.RiderID})
	if err != nil {
		return err
	}
	if accepted.Status != courier.AcceptJobResultStatusAssigned {
		return fmt.Errorf("now %s: the customer has to pay first", accepted.Status)
	}
	if offer.RiderName != nil {
		fmt.Println(*offer.RiderName, "has the job")
	}

	// 4. Run it, stop by stop. NextStopID is nil when the job is over.
	for {
		answer, err := client.GetJob(ctx, request.ID)
		if err != nil {
			return err
		}
		job := answer.Job
		if job == nil {
			return fmt.Errorf("expected a job, got a %s", answer.Object)
		}
		if job.NextStopID == nil {
			fmt.Println("The job is", job.Status)
			break
		}
		i := slices.IndexFunc(job.Stops, func(s courier.JobStop) bool { return s.ID == *job.NextStopID })
		if i < 0 || job.RiderID == nil || job.Practice == nil {
			return errors.New("the job does not have what a practice job has")
		}
		if err := runStop(ctx, client, job, job.Stops[i]); err != nil {
			return err
		}
		fmt.Printf("%s %d of %d done\n", job.Stops[i].Kind, i+1, len(job.Stops))
	}

	// 5. What your webhook address would have received.
	events, err := client.ListPracticeEvents(ctx)
	if err != nil {
		return err
	}
	var types []string
	for _, event := range events.Items {
		if jobOf(event) == created.JobID {
			types = append(types, string(event.Envelope().Type))
		}
	}
	slices.Reverse(types) // the newest comes first
	fmt.Println("Events:", strings.Join(types, ", "))
	return nil
}

// jobOf is the job an event is about, or "" when it is not about a job.
func jobOf(event courier.CourierEvent) string {
	switch e := event.(type) {
	case *courier.JobRequestedEvent:
		return e.Data.Object.ID
	case *courier.JobRequestClosedEvent:
		return e.Data.Object.ID
	case *courier.JobAssignedEvent:
		return e.Data.Object.ID
	case *courier.JobUnassignedEvent:
		return e.Data.Object.ID
	case *courier.JobChangedEvent:
		return e.Data.Object.ID
	case *courier.JobCancelledEvent:
		return e.Data.Object.ID
	case *courier.JobCompletedEvent:
		return e.Data.Object.ID
	default:
		return ""
	}
}

func findRequest(ctx context.Context, client *courier.CourierClient, jobID string) (courier.JobRequest, error) {
	requests := client.ListJobRequests(ctx, nil)
	for requests.Next() {
		if request := requests.Item(); request.ID == jobID {
			return request, nil
		}
	}
	if err := requests.Err(); err != nil {
		return courier.JobRequest{}, err
	}
	return courier.JobRequest{}, errors.New("the request is gone already: run this again")
}

func runStop(ctx context.Context, client *courier.CourierClient, job *courier.Job, stop courier.JobStop) error {
	riderID := *job.RiderID
	// In real life: where the rider's phone says they are.
	here := courier.RiderLocation{Lat: job.Practice.StandHere.Lat, Lon: job.Practice.StandHere.Lon}
	if _, err := client.ArriveAtStop(ctx, stop.ID, courier.ArriveAtStopRequest{RiderID: riderID, Location: here}); err != nil {
		return err
	}

	if stop.Kind == courier.StopKindPickup && stop.CodeRequired {
		// The rider shows this code, and the sender confirms it. Never log it.
		if _, err := client.GetPickupCode(ctx, stop.ID, courier.GetPickupCodeQuery{RiderID: riderID}); err != nil {
			return err
		}
		_, err := client.PlayPracticeEvent(ctx, job.ID, courier.PlayPracticeEventRequest{Event: courier.PracticeEventSenderConfirmsPickup})
		return err
	}
	// At a drop-off the receiver tells the rider their code.
	done := courier.CompleteStopRequest{RiderID: riderID, Location: here}
	if stop.CodeRequired {
		done.Code = job.Practice.DropoffCode
	}
	_, err := client.CompleteStop(ctx, stop.ID, done)
	return err
}
