# Mail, Node and AI

## Mail (Mailpit)

Every email your sites send is caught, so nothing reaches real people. Open
the inbox from the **Mail** page or at `http://mailpit.test`. PHP's `mail()`
goes there, and ForgeSites' local config points WP Mail SMTP at it. If Mailpit
is missing, Home offers to install it.

## Node

Node versions come from **nvm**, which the team already uses. The **Node**
page installs nvm if it's missing (Set up this computer installs it too), lists, installs and uninstalls versions,
sets the default, and shows which sites ask for a version (`.nvmrc`,
`.node-version`).

## AI (Claude Code)

The **AI** page:

- installs or updates **Claude Code** in WSL (Set up this computer installs
  and connects it too),
- connects ForgeSites to it (and to Claude Desktop), so Claude can list your
  sites, read their logs and caught mail, take and restore snapshots, run
  wp-cli and Terminus, switch PHP and pull from Pantheon. It can never push.

## Tools: video compression

**Tools > Video compression** makes a smaller copy of a video for a website.

![Video compression](img/tools-video.png)

1. Press **Choose Video...** (or type a path, on Windows or in WSL).
2. Pick the **format**: **MP4 (H.264)** plays everywhere; **WebM (VP9)** is
   smaller, good for hero loops, and slower to make.
3. Pick the **quality**: High quality, **Balanced** (what the team uses for
   most videos) or Smallest file. Optionally cap the **size** (for example
   1920 px wide; never made larger) and **remove the sound** for background
   videos.
4. Press **Compress**. A progress bar shows how far it is; Cancel stops it
   and removes the half-made file.

The copy is saved next to the original as `<name>-optimized.mp4` (or `.webm`,
then `-optimized-2` and so on); the original is never changed. When it's done
the page shows the sizes before and after, with **Play** and **Show Folder**.

The first time, the page offers **Install ffmpeg** (Ubuntu's package, with
apt). The settings are the team's usual commands: MP4 is `libx264 -preset
slow -crf 23 -profile:v high -level 4.2 -pix_fmt yuv420p -movflags +faststart`
with AAC 128k sound; WebM is `libvpx-vp9 -crf 35 -b:v 0 -row-mt 1` with Opus
sound. High quality and Smallest file move the CRF (MP4 20/28, WebM 31/40).
