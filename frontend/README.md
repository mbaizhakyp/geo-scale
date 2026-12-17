# GeoScale dashboard

The [dashboard route](src/app/dashboard/page.tsx) polls the local Go API at `http://localhost:8080/density` every second. The [map component](src/components/Map.tsx) draws H3 cells with deck.gl over Mapbox.

Follow the [full setup guide](../README.md#run-locally) to start the data services and configure `NEXT_PUBLIC_MAPBOX_ACCESS_TOKEN` in `.env.local`. From this directory, run `npm ci` and `npm run dev`, then open [the dashboard](http://localhost:3000/dashboard).

Use **View: 3D** to switch to an overhead view. Hover over a hexagon for its ID and recent ping count. [How to interpret the counters](../README.md#what-the-numbers-mean)
