FROM gotenberg/gotenberg:9-chromium

# Bundle permissive OFL fonts so Chromium can embed them without any
# outbound network access (the container only joins an internal network).
USER root
COPY fonts/LiberationSans-Regular.ttf /usr/local/share/fonts/
COPY fonts/LiberationSans-Bold.ttf /usr/local/share/fonts/
COPY fonts/LiberationSans-Italic.ttf /usr/local/share/fonts/
COPY fonts/LiberationSans-BoldItalic.ttf /usr/local/share/fonts/
COPY fonts/OFL.txt /usr/local/share/fonts/Liberation-OFL.txt
RUN fc-cache -f && chmod 0644 /usr/local/share/fonts/LiberationSans-*.ttf /usr/local/share/fonts/Liberation-OFL.txt

USER gotenberg
