FROM golang:1.26.5-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/actionflow ./cmd/api

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/actionflow /actionflow
USER nonroot:nonroot
EXPOSE 8080 9090
ENTRYPOINT ["/actionflow"]
CMD ["serve"]
