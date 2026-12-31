FROM golang:1.27.5 AS build
WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /app/host ./cmd/host && \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /app/migrate ./cmd/migrate

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /app/host /app/host
COPY --from=build /app/migrate /app/migrate
EXPOSE 8080 9090
USER 65532:65532
ENTRYPOINT ["/app/host"]
