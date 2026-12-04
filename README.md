# Digital Footprint Tracker API

I made this because I wanted to see, in one place, how much of my life is out there on the internet. Every app and website I use knows something about me, and I kept losing track of which ones had what.

So this app keeps a list of all my accounts and services, like Facebook, Gmail, and my bank app. For each one I write down what kind it is, what data it has about me, and how risky that is. If something bad happens, like a breach or a leak, I add it as an exposure on that account, with the date and what happened.

There is also a report page that sums it all up: how many accounts I have, how many are high risk, and the most recent exposures. That way I can see at a glance where I should be careful.

Everything is saved in a file, so it is still there when I restart it. There is no database to set up. To keep other people from changing my list, I can set an API key, and then only requests with that key can add, change, or delete anything. Reading is open.

To run it, you need Go, then type go run . in your terminal. The server runs on port 9023, and you can see your accounts at localhost:9023/records.

I wrote tests for it too, and they all pass. You can run them with go test ./...
