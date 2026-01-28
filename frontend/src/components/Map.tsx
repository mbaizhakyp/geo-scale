'use client';

import React, { useState, useMemo } from 'react';
import DeckGL from '@deck.gl/react';
import { H3HexagonLayer } from '@deck.gl/geo-layers';
import { Map as MapboxMap } from 'react-map-gl/mapbox';
import 'mapbox-gl/dist/mapbox-gl.css';

const MAPBOX_ACCESS_TOKEN = process.env.NEXT_PUBLIC_MAPBOX_ACCESS_TOKEN;

const INITIAL_VIEW_STATE = {
  latitude: 33.5186, // Birmingham, AL
  longitude: -86.8104,
  zoom: 11,
  pitch: 45,
  bearing: 0
};

type DensityData = {
  h3_index: string;
  count: number;
};

type MapProps = {
  data: DensityData[];
};

export default function Map({ data }: MapProps) {
  const [hoverInfo, setHoverInfo] = useState<any>(null);

  // Sequential scaling: Yellow -> Orange -> Red
  // 0  -> Yellow [253, 224, 71]  (yellow-300)
  // 25 -> Orange [249, 115, 22]  (orange-500)
  // 50 -> Red    [185, 28, 28]   (red-700)
  const getHexColor = (count: number): [number, number, number] => {
    const max = 50;
    const val = Math.min(Math.max(count, 0), max);

    // Color Stops
    const stops = [
      { val: 0, color: [253, 224, 71] }, // Yellow
      { val: 25, color: [249, 115, 22] }, // Orange
      { val: 50, color: [185, 28, 28] }   // Red
    ];

    // Find segment
    let start = stops[0];
    let end = stops[1];
    if (val > 25) {
      start = stops[1];
      end = stops[2];
    }

    // Interpolate
    const t = (val - start.val) / (end.val - start.val);

    const r = Math.round(start.color[0] + t * (end.color[0] - start.color[0]));
    const g = Math.round(start.color[1] + t * (end.color[1] - start.color[1]));
    const b = Math.round(start.color[2] + t * (end.color[2] - start.color[2]));

    return [r, g, b];
  };

  const [show3D, setShow3D] = useState(true);

  // Update view state when toggling 3D
  const viewState = useMemo(() => ({
    ...INITIAL_VIEW_STATE,
    pitch: show3D ? 45 : 0,
    bearing: show3D ? 20 : 0
  }), [show3D]);

  const layers = [
    new H3HexagonLayer<DensityData>({
      id: 'h3-hexagon-layer',
      data,
      pickable: true,
      wireframe: false,
      filled: true,
      opacity: 0.6, // Transparent enough to see the map
      coverage: 0.9, // Hexagon gaps
      extruded: show3D,
      getHexagon: d => d.h3_index,
      getFillColor: d => getHexColor(d.count),
      getElevation: d => d.count,
      elevationScale: 0.1,
      onHover: info => setHoverInfo(info),
      autoHighlight: true,
      transitions: {
        getElevation: 600,
        getFillColor: 600
      },
      material: show3D ? {
        ambient: 0.6,
        diffuse: 0.9,
        shininess: 32,
        specularColor: [51, 51, 51]
      } : undefined
    })
  ];

  return (
    <div className="relative w-full h-full">
      <DeckGL
        initialViewState={viewState}
        controller={true}
        layers={layers}
      >
        <MapboxMap
          mapboxAccessToken={MAPBOX_ACCESS_TOKEN}
          mapStyle="mapbox://styles/mapbox/dark-v11"
        />

        {/* View Controls */}
        <div className="absolute bottom-8 right-4 z-20 flex flex-col gap-2">
          <button
            onClick={() => setShow3D(!show3D)}
            className="bg-slate-900/90 text-white px-4 py-2 rounded-lg text-xs font-bold uppercase tracking-wider hover:bg-slate-800 transition-colors border border-slate-700 backdrop-blur"
          >
            {show3D ? 'View: 3D' : 'View: 2D'}
          </button>
        </div>

        {hoverInfo && hoverInfo.object && (
          <div
            className="absolute z-10 bg-gray-900 text-white p-3 rounded shadow-lg pointer-events-none text-sm"
            style={{ left: hoverInfo.x, top: hoverInfo.y }}
          >
            <div className="font-bold">H3 Index: {hoverInfo.object.h3_index}</div>
            <div>Shoppers: {hoverInfo.object.count}</div>
          </div>
        )}
      </DeckGL>
    </div>
  );
}
