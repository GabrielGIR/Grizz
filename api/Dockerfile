# La imagen de la API y de la tarea diaria (ADR-0011). Se construye desde api/:
#
#   docker build -t grizz .
#   docker run --rm -p 8080:8080 -e BASE_DATOS_URL=... grizz                  la API
#   docker run --rm -e BASE_DATOS_URL=... grizz /datos-externos               la tarea
#
# En AWS las dos Lambdas usan la misma imagen, cada una con su comando.

FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS compilar
WORKDIR /codigo
# Primero lo que casi no cambia: así Docker no baja las librerías en cada build.
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG TARGETARCH
RUN CGO_ENABLED=0 GOOS=linux GOARCH=$TARGETARCH \
    go build -trimpath -ldflags="-s -w" -o /salida/ ./cmd/api ./cmd/datos-externos

# Sin shell ni nada más que los certificados: menos para actualizar y para atacar.
FROM gcr.io/distroless/static-debian12:nonroot
# Traduce los eventos de Lambda a HTTP. Fuera de Lambda no hace nada.
COPY --from=public.ecr.aws/awsguru/aws-lambda-adapter:1.1.0 /lambda-adapter /opt/extensions/lambda-adapter
COPY --from=compilar /salida/api /salida/datos-externos /
EXPOSE 8080
CMD ["/api"]
