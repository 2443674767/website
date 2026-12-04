export const tidecapeModel = 'tidecapeAlpine'

export default {
    flight: [{name:'skyFlightOverview'}, {name:'skyDrone'}],
    flightChunks: ('Arcade AtlasObservatory BeaconHead Blog CedarShelf Chat CopperArch Crossroads FarRidge ' +
        'FernSkerry Information Intro Konami LaunchCay LeewardSkerry LowSkerry MeridianViaduct MillHill ' +
        'Mountain NorthPines PendantReef Playground Projects Requirements SundialSpire TwinSummit Wigs')
        .split(' ').map(id => ({name:'skyChunk' + id})),
    tidecape: [{ name: tidecapeModel }],
    core: [
        { name: 'matcapBeige', type: 'texture' },
        { name: 'matcapBlack', type: 'texture' },
        { name: 'matcapOrange', type: 'texture' },
        { name: 'matcapRed', type: 'texture' },
        { name: 'matcapWhite', type: 'texture' },
        { name: 'matcapGreen', type: 'texture' },
        { name: 'matcapBrown', type: 'texture' },
        { name: 'matcapGray', type: 'texture' },
        { name: 'matcapEmeraldGreen', type: 'texture' },
        { name: 'matcapPurple', type: 'texture' },
        { name: 'matcapBlue', type: 'texture' },
        { name: 'matcapYellow', type: 'texture' },
        { name: 'matcapMetal', type: 'texture' },
        { name: 'introStaticBase' },
        { name: 'introStaticCollision' },
        { name: 'introStaticFloorShadow', type: 'texture' },
        { name: 'introInstructionsLabels' },
        { name: 'introInstructionsArrows', type: 'texture' },
        { name: 'introInstructionsControls', type: 'texture' },
        { name: 'introInstructionsOther', type: 'texture' },
        { name: 'introArrowKeyBase' },
        { name: 'introArrowKeyCollision' },
        { name: 'brickBase' },
        { name: 'brickCollision' },
        { name: 'hornBase' },
        { name: 'hornCollision' },
        { name: 'areaKeyEnter', type: 'texture' },
        { name: 'areaEnter', type: 'texture' },
        { name: 'tilesABase' },
        { name: 'tilesACollision' },
        { name: 'tilesBBase' },
        { name: 'tilesBCollision' },
        { name: 'tilesCBase' },
        { name: 'tilesCCollision' },
        { name: 'tilesDBase' },
        { name: 'tilesDCollision' },
        { name: 'tilesEBase' },
        { name: 'tilesECollision' }
    ],
    defaultCar: [
        { name: 'carDefaultChassis' },
        { name: 'carDefaultWheel' },
        { name: 'carDefaultBackLightsBrake' },
        { name: 'carDefaultBackLightsReverse' },
        { name: 'carDefaultAntena' }
    ],
    cyberTruck: [
        { name: 'carCyberTruckChassis' },
        { name: 'carCyberTruckWheel' },
        { name: 'carCyberTruckBackLightsBrake' },
        { name: 'carCyberTruckBackLightsReverse' },
        { name: 'carCyberTruckAntena' },
        { name: 'bowlingBallBase' },
        { name: 'bowlingBallCollision' }
    ],
    projects: [
        { name: 'projectsDistinctionsAwwwardsBase' },
        { name: 'projectsDistinctionsAwwwardsCollision' },
        { name: 'projectsDistinctionsFWABase' },
        { name: 'projectsDistinctionsFWACollision' },
        { name: 'projectsDistinctionsCSSDABase' },
        { name: 'projectsDistinctionsCSSDACollision' },
        { name: 'projectsGitHubProfile', type: 'texture' },
        { name: 'projectsHelloGitHubFloor', type: 'texture' },
        { name: 'projectsWorksAFloor', type: 'texture' },
        { name: 'projectsWorksBFloor', type: 'texture' },
        { name: 'projectsWorksCFloor', type: 'texture' },
        { name: 'projects2026Robotics', type: 'texture' },
        { name: 'projects2026Simulation', type: 'texture' },
        { name: 'projects2026AI', type: 'texture' },
        { name: 'projectsLabMapPoster', type: 'texture' },
        { name: 'projects2026Floor', type: 'texture' },
        { name: 'areaOpen', type: 'texture' },
        { name: 'projectsBoardStructure' },
        { name: 'projectsBoardCollision' },
        { name: 'projectsBoardStructureFloorShadow', type: 'texture' },
        { name: 'projectsBoardPlane' }
    ],
    projectPatrol: [
        { name: 'projects2026Unitree' }
    ],
    projectLabMap: [
        { name: 'projectsLabMap' }
    ],
    information: [
        { name: 'informationStaticFloorShadow', type: 'texture' },
        { name: 'informationStaticBase' },
        { name: 'informationStaticCollision' }
    ],
    playground: [
        { name: 'playgroundStaticBase' },
        { name: 'playgroundStaticCollision' },
        { name: 'playgroundStaticFloorShadow', type: 'texture' },
        { name: 'bowlingBallBase' },
        { name: 'bowlingBallCollision' },
        { name: 'bowlingPinBase' },
        { name: 'bowlingPinCollision' },
        { name: 'areaReset', type: 'texture' }
    ],
    wigs: [
        { name: 'areaQuestionMark', type: 'texture' },
        { name: 'wig1' },
        { name: 'wig2' },
        { name: 'wig3' },
        { name: 'wig4' }
    ],
    konami: [
        { name: 'lemonBase' },
        { name: 'lemonCollision' },
        { name: 'konamiLabel', type: 'texture' },
        { name: 'konamiLabelTouch', type: 'texture' }
    ]
}
