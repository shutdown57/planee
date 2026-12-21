FROM golang:1.27.5-trixie AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -o /planee ./cmd/planee

FROM debian:trixie-slim
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates && rm -rf /var/lib/apt/lists/*
WORKDIR /app
COPY --from=build /planee /usr/local/bin/planee
COPY migrations ./migrations
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["planee"]
CMD ["serve"]
