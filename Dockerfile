FROM golang:1.25 AS build
WORKDIR /src
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/calator ./cmd/calator && mkdir /out/data

FROM gcr.io/distroless/static:nonroot
COPY --from=build /out/calator /calator
COPY --from=build --chown=nonroot:nonroot /out/data /data
ENV CALATOR_LEDGER=/data/ledger.json
VOLUME /data
EXPOSE 8080
ENTRYPOINT ["/calator"]
