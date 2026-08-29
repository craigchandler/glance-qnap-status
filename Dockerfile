FROM golang:1.23-alpine AS build
WORKDIR /src
COPY go.mod ./
RUN go mod download
COPY . .
ARG VERSION=dev
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /out/qnap-status ./cmd/qnap-status

FROM scratch
COPY --from=build /out/qnap-status /qnap-status
EXPOSE 8787
ENTRYPOINT ["/qnap-status"]
