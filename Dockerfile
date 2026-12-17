FROM golang:1.26-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY planner.go retention.go ./
RUN CGO_ENABLED=0 go build -trimpath -o /planner .
FROM scratch
COPY --from=build /planner /planner
COPY examples/node.json /examples/node.json
USER 65532:65532
ENTRYPOINT ["/planner"]
