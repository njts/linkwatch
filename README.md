# linkwatch

linkwatch checks a list of web pages on a schedule (status code, response time and page title) and serves the results over a small HTTP API built with Gin. Targets, the check interval and the timeout are set in `linkwatch.yaml`.

- `GET /api/status`: the latest result for each target (public).
- `POST /api/targets` and `POST /api/checks`: add a target, or check every target now (token with scope `write`).
- `GET /api/export?name=weekly`: download every kept result as CSV (token with scope `read`).

API tokens are HS256 JWTs signed with `LINKWATCH_JWT_SECRET` (see `.env.example`). Run it with `go run . -config linkwatch.yaml` (Go 1.19), test it with `go vet ./... && go test ./...`, or build the image with `docker build -t linkwatch .`.
