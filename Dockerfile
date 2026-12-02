FROM golang:1.27.4-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/goshort . && mkdir -p /out/data

FROM gcr.io/distroless/static-debian13:nonroot
WORKDIR /app
COPY --from=build --chown=nonroot:nonroot /out/goshort /app/goshort
COPY --from=build --chown=nonroot:nonroot /out/data /data
ENV APP_HOST=0.0.0.0 APP_PORT=8080 APP_BASE_URL=http://localhost:8080 DATABASE_PATH=/data/goshort.db
EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT ["/app/goshort"]
