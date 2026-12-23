# Demo-only image for the presentation; the service image is built from ./Dockerfile.
# Build context: the repository root.
FROM golang:1.26.5-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/demo-events ./cmd/demo-events

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/demo-events /demo-events
USER nonroot:nonroot
EXPOSE 8080
ENTRYPOINT ["/demo-events"]
