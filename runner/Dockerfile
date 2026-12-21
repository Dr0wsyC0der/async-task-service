# Один образ содержит Python и оба компилятора C.
FROM python:3.14-slim-trixie
RUN apt-get update \
    && apt-get install -y --no-install-recommends gcc clang libc6-dev \
    && rm -rf /var/lib/apt/lists/*
WORKDIR /work
# UID и GID совпадают с владельцем временной рабочей папки в настройках раннера.
USER 10001:10001