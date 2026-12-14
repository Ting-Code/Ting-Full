# syntax=docker/dockerfile:1
# 网关和系统服务共用，构建时用 MODULE 选模块。构建上下文是仓库根目录。

FROM maven:3.9-eclipse-temurin-21 AS build
ARG MODULE
WORKDIR /src
COPY pom.xml .
COPY common common
COPY gateway gateway
COPY system system
# 本地仓库放进构建缓存，改代码重建时不用重新下载依赖
RUN --mount=type=cache,target=/root/.m2 \
    mvn -B -q package -DskipTests -pl ${MODULE} -am

FROM eclipse-temurin:21-jre
ARG MODULE
WORKDIR /app
# 不用 root 跑；Nacos 客户端和 Sentinel 会往用户目录写缓存和日志，所以要建家目录
RUN groupadd --system app && useradd --system --create-home --gid app app
COPY --from=build /src/${MODULE}/target/${MODULE}-*.jar app.jar
USER app
ENV JAVA_OPTS="-XX:MaxRAMPercentage=75 -XX:+ExitOnOutOfMemoryError"
EXPOSE 8080 8081
ENTRYPOINT ["sh", "-c", "exec java $JAVA_OPTS -jar app.jar"]
