# Ferramentas para compilar o aplicativo Android. Usado por scripts/build-android.sh.
FROM ghcr.io/cirruslabs/android-sdk:36
RUN yes | sdkmanager --licenses >/dev/null; sdkmanager "platforms;android-37.0" "build-tools;37.0.0" >/dev/null
