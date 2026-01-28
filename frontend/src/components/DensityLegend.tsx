'use client';

export default function DensityLegend() {
    return (
        <div className="absolute top-4 right-4 bg-gray-900/80 backdrop-blur text-white p-4 rounded-lg shadow-xl z-20">
            <h3 className="font-bold mb-2 text-sm uppercase tracking-wide">Shopper Density</h3>
            <div className="flex items-center space-x-2 text-xs">
                <span>0</span>
                <div className="w-32 h-2 rounded bg-gradient-to-r from-yellow-300 via-orange-500 to-red-700"></div>
                <span>50+</span>
            </div>
        </div>
    );
}
