# GitHub in DSE 0.39.1

Public repositories work without authentication. For a private repository the user and the GitHub App both need access. The repository owner sets up the app once for private testing.

## Register the app

1. Open [New GitHub App](https://github.com/settings/apps/new). Use a unique name and your DSE repository URL for the homepage.
2. Enable **Device Flow**. Leave the callback blank, and clear **Active** under Webhook.
3. Set repository **Contents** to **Read-only** and keep the required metadata access. No other permissions are needed. Select **Only on this account** for a personal test.
4. Create the app and choose **Install App**. Select the account and only the DSE and mod repositories that you want this app to access.
5. From **General** copy the public **Client ID** beginning with Iv. DSE never needs a client secret, private key, personal access token or GitHub password.

GitHub documents these settings in [Registering a GitHub App](https://docs.github.com/en/apps/creating-github-apps/registering-a-github-app/registering-a-github-app) and [User authorization](https://docs.github.com/en/apps/creating-github-apps/authenticating-with-a-github-app/generating-a-user-access-token-for-a-github-app).

## Connect and install

1. Choose **Sign in**. Enter the public client ID in the GitHub field and choose **Connect**. After the first successful sign-in DSE remembers the client ID in that profile.
2. Review the prompt, then enter the displayed code at [GitHub device login](https://github.com/login/device). Verify the app and permissions before approving. Use **Cancel** in DSE to stop waiting.
3. Paste the mod repository URL into the GitHub field and choose **Add / link**. Confirm the package name, source and permissions. New installations start disabled. Linking a matching ID leaves your current ZIP or folder alone.
4. Choose **Check updates**. Activity shows DSE and mod versions. Select **Details** for the linked source. Access errors mean unknown status. Back up before any manual upgrade. See the [package rules](MODDING.md#github-distribution) for tag selection and fallback behavior.
5. Sign in again after expiry or restart. **Sign out** clears the local authorization. Revoke access in GitHub if needed. To switch apps while signed out, enter a different public client ID before selecting **Sign in**.

The launcher contacts GitHub only when requested. Tokens stay in process memory. Lua mods do not receive credentials. Launcher downloads follow a restricted list of GitHub asset hosts and strip authorization on redirects.

## Verification

The CrossOver tests reached GitHub anonymously and rejected a non-mod source archive. A simulated GitHub service exercised disabled installation, source linking, version comparison, cancellation, private archive validation, authorization polling, denial and redirect handling. Test packages included a wrapped content ZIP and a script-only source tree. Live private sign-in, downloading private content with a real grant and native Windows remain unverified.
