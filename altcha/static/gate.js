const widget = document.getElementById("altcha");
const error = document.getElementById("altcha-error");

const reload_key = "altcha-reloaded";

function fail(message) {
    error.textContent = message;
}

widget.addEventListener("statechange", async (ev) => {

    if (ev.detail.state !== "verified") {
        return;
    }

    // Being shown this page again immediately after verifying means the session cookie was not kept.
    // Stop here rather than reloading forever.
    const last = Number(sessionStorage.getItem(reload_key));

    if (last && Date.now() - last < 10000) {
        fail("Your browser did not keep the session cookie. Please enable cookies and try again later.");
        return;
    }

    try {
        const rsp = await fetch(widget.dataset.verifyUrl, {
            method: "POST",
            body: new URLSearchParams({ altcha: ev.detail.payload }),
        });

        if (!rsp.ok) {
            fail("Verification failed. Please reload the page to try again.");
            return;
        }

    } catch (err) {
        console.error("Failed to verify solution", err);
        fail("Verification failed. Please reload the page to try again.");
        return;
    }

    sessionStorage.setItem(reload_key, Date.now());
    window.location.reload();
});
