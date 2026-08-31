# waysdrop-go

Official Waysdrop Partner API SDK for Go.

## Install

```bash
go get github.com/waysdrop/waysdrop-go
```

## Quickstart

```go
client, err := waysdrop.NewClient(waysdrop.Options{
    APIKey: os.Getenv("WAYSDROP_API_KEY"),
})
account, err := client.GetAccount()
```

## Webhooks

```go
if !waysdrop.VerifySignature(rawBody, r.Header.Get("x-waysdrop-signature"), apiKey) {
    http.Error(w, "invalid signature", http.StatusUnauthorized)
    return
}
event, data, err := waysdrop.ParseWebhook(rawBody)
```

## License

MIT
