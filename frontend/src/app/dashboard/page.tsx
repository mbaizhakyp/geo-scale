'use client';

import dynamic from 'next/dynamic';
import useSWR from 'swr';
import React, { useMemo } from 'react';
import densityLegend from '@/components/DensityLegend';
import { Loader2 } from 'lucide-react';

// Dynamically import Map to disable SSR as DeckGL requires window/WebGL
const Map = dynamic(() => import('@/components/Map'), {
    ssr: false,
    loading: () => (
        <div className="flex items-center justify-center h-full w-full bg-slate-900 text-white">
            <div className="flex flex-col items-center gap-2">
                <Loader2 className="h-8 w-8 animate-spin text-emerald-500" />
                <p className="text-sm text-slate-400">Initializing WebGL...</p>
            </div>
        </div>
    )
});

const DensityLegend = dynamic(() => import('@/components/DensityLegend'), { ssr: false });

const API_URL = 'http://localhost:8080/density';

const fetcher = (url: string) => fetch(url).then((res) => res.json());

export default function DashboardPage() {
    const { data: rawData, error, isLoading } = useSWR(API_URL, fetcher, {
        refreshInterval: 1000, // Poll every 1 second
        fallbackData: {},
    });

    const formattedData = useMemo(() => {
        if (!rawData) return [];
        return Object.entries(rawData).map(([h3_index, count]) => ({
            h3_index,
            count: Number(count),
        }));
    }, [rawData]);

    const { totalShoppers, maxDensity } = useMemo(() => {
        if (!formattedData.length) return { totalShoppers: 0, maxDensity: 0 };
        const total = formattedData.reduce((acc, curr) => acc + curr.count, 0);
        const max = Math.max(...formattedData.map(d => d.count));
        return { totalShoppers: total, maxDensity: max };
    }, [formattedData]);

    return (
        <main className="relative w-screen h-screen bg-slate-950 overflow-hidden">
            {/* Header Overlay */}
            <div className="absolute top-6 left-6 z-10 pointer-events-none">
                <div className="flex items-center gap-3">
                    <h1 className="text-3xl font-bold text-white tracking-tighter drop-shadow-md">
                        Geo<span className="text-yellow-400">Scale</span>
                    </h1>
                    <div className="flex items-center gap-1.5 bg-slate-900/50 backdrop-blur px-2 py-1 rounded-full border border-slate-800">
                        <span className="relative flex h-2.5 w-2.5">
                            <span className="animate-ping absolute inline-flex h-full w-full rounded-full bg-emerald-400 opacity-75"></span>
                            <span className="relative inline-flex rounded-full h-2.5 w-2.5 bg-emerald-500"></span>
                        </span>
                        <span className="text-xs font-bold text-emerald-400 uppercase tracking-wider">Live</span>
                    </div>
                </div>
                <div className="flex flex-col mt-1">
                    <p className="text-slate-400 text-sm font-medium">Real-time Density Heatmap</p>
                    <p className="text-slate-500 text-xs mt-0.5">Last updated: Just now</p>
                </div>
            </div>

            {/* Stats Overlay */}
            <div className="absolute bottom-6 left-6 z-10 pointer-events-none flex gap-4">
                <div className="bg-slate-900/80 backdrop-blur border border-slate-800 p-4 rounded-xl shadow-2xl min-w-[140px]">
                    <div className="text-xs text-slate-400 uppercase tracking-wider mb-1">Total Shoppers</div>
                    <div className="text-2xl font-mono text-white font-bold">
                        {totalShoppers.toLocaleString()}
                    </div>
                </div>
                <div className="bg-slate-900/80 backdrop-blur border border-slate-800 p-4 rounded-xl shadow-2xl min-w-[140px]">
                    <div className="text-xs text-slate-400 uppercase tracking-wider mb-1">Max Density</div>
                    <div className="text-2xl font-mono text-white font-bold">
                        {maxDensity} <span className="text-sm text-slate-500 font-normal">/ cell</span>
                    </div>
                </div>
                <div className="bg-slate-900/80 backdrop-blur border border-slate-800 p-4 rounded-xl shadow-2xl min-w-[140px]">
                    <div className="text-xs text-slate-400 uppercase tracking-wider mb-1">Active Cells</div>
                    <div className="text-2xl font-mono text-white font-bold">
                        {formattedData.length.toLocaleString()}
                    </div>
                </div>
            </div>

            {/* Main Map */}
            <div className="absolute inset-0 z-0">
                <Map data={formattedData} />
            </div>

            {/* Legend */}
            <DensityLegend />

            {/* Error Toast */}
            {error && (
                <div className="absolute bottom-6 right-6 z-50 bg-red-500/90 text-white px-4 py-2 rounded shadow-lg backdrop-blur text-sm font-medium">
                    Connection to API failed. Retrying...
                </div>
            )}
        </main>
    );
}
