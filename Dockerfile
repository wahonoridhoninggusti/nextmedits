FROM golang:1.20-alpine AS build
WORKDIR /src
COPY . .
RUN apk add --no-cache git
RUN go build -o /app ./cmd/server

FROM alpine:3.18
RUN apk add --no-cache postgresql-client
COPY --from=build /app /app
COPY wait-for-db.sh /wait-for-db.sh
RUN chmod +x /wait-for-db.sh
EXPOSE 8080
ENTRYPOINT ["/wait-for-db.sh", "/app"]
