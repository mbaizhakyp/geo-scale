'use client';

import React, { useState, useMemo } from 'react';
import DeckGL from '@deck.gl/react';
import { H3HexagonLayer } from '@deck.gl/geo-layers';
import { Map as MapboxMap } from 'react-map-gl/mapbox';
import 'mapbox-gl/dist/mapbox-gl.css';
import { scaleLinear } from 'd3-scale';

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

  // Calculate max count for color scaling
  const maxCount = useMemo(() => {
    return data.length > 0 ? Math.max(...data.map(d => d.count)) : 100;
  }, [data]);

  const colorScale = useMemo(() => {
    return scaleLinear<string>()
      .domain([0, maxCount])
      .range(['#10B981', '#EF4444']) // emerald-500 to red-500
      .clamp(true);
  }, [maxCount]);

  // Convert hex color to RGB array for Deck.gl
  const getHexColor = (count: number): [number, number, number] => {
    const hex = colorScale(count);
    const r = parseInt(hex.slice(1, 3), 16);
    const g = parseInt(hex.slice(3, 5), 16);
    const b = parseInt(hex.slice(5, 7), 16);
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
        <div className="absolute top-4 left-4 z-20 flex flex-col gap-2">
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
