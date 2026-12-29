FROM golang:1.26-alpine

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN go build -o /growforecast ./cmd/api
RUN go build -o /growforecast-worker ./cmd/worker
RUN go build -o /growforecast-migrate ./cmd/migrate

EXPOSE 8080

CMD ["/growforecast"]
