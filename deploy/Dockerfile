# The image on the server: the binary deploy/update.sh built on your computer, in a tiny base with nothing else.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --chown=nonroot:nonroot out/ /
ENV CALLBACK_DATA=/data CALLBACK_ADDR=:8080
VOLUME /data
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s CMD ["/callback", "health"]
ENTRYPOINT ["/callback"]
