# syntax=docker/dockerfile:1
# 网关和系统服务共用，构建时用 MODULE 选模块。构建上下文是仓库根目录。
# 国内构建示例：
#   docker build -f deploy/java.Dockerfile --build-arg MODULE=system \
#     --build-arg MAVEN_MIRROR_URL=https://maven.aliyun.com/repository/public .

FROM maven:3.9-eclipse-temurin-21 AS build
ARG MODULE
# 可选：Maven 中央库镜像（留空则用官方）
ARG MAVEN_MIRROR_URL=
WORKDIR /src
COPY pom.xml .
COPY common common
COPY gateway gateway
COPY system system
COPY doc doc
RUN if [ -n "$MAVEN_MIRROR_URL" ]; then \
      mkdir -p /root/.m2 && \
      printf '%s\n' \
        '<settings xmlns="http://maven.apache.org/SETTINGS/1.2.0">' \
        '  <mirrors><mirror>' \
        '    <id>mirror</id><name>build mirror</name>' \
        "    <url>${MAVEN_MIRROR_URL}</url>" \
        '    <mirrorOf>*</mirrorOf>' \
        '  </mirror></mirrors>' \
        '</settings>' > /root/.m2/settings.xml; \
    fi
# 本地仓库放进构建缓存，改代码重建时不用重新下载依赖
RUN --mount=type=cache,target=/root/.m2/repository \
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